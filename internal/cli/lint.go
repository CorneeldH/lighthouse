package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/gate"
	"github.com/CorneeldH/lighthouse/internal/lintcheck"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/vulnscan"
)

// lintUnchecked is the end of a run that could not check: the reason on stderr, exit 3.
func lintUnchecked(cmd *cobra.Command, err error) error {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "lint check: COULD NOT CHECK — %v\n", err)
	return &exitError{code: gate.Unchecked, err: errSilent}
}

// lintOutcome is what a lint check found: the linter wiring, then the vuln-scan CI check. A
// failed check is in resErr (the run could not start) or vulnErr.
type lintOutcome struct {
	res     lintcheck.Result
	resErr  error
	vuln    []string
	vulnErr error
}

// lintGather checks the wiring of the linters of langs (empty: the packs of the manifest) under
// root and the vuln-scan CI files, and prints nothing.
func lintGather(root string, langs []lintcheck.Lang, dirs []string, forgeKind string) lintOutcome { // lighthouse: allow-language
	checkers := map[lintcheck.Lang]lintcheck.Checker{ // lighthouse: allow-language
		"python":     lintcheck.PythonChecker{},
		"go":         lintcheck.GoChecker{},
		"shell":      lintcheck.ShellChecker{},
		"node":       lintcheck.NodeChecker{},
		"powershell": lintcheck.PowershellChecker{},
	}
	env := lintcheck.Env{Root: root, ForgeKind: forgeKind}
	var o lintOutcome
	o.res, o.resErr = lintcheck.Check(lintcheck.Options{Root: root, Langs: langs, Dirs: dirs, Checkers: checkers}, env)
	o.vuln, o.vulnErr = vulnscan.CheckCI(root, forgeKind)
	return o
}

// print writes the outcome as text: the findings and wired lines to out, what could not be
// checked to errOut.
func (o lintOutcome) print(out, errOut io.Writer) {
	if o.resErr != nil {
		lintcheck.PrintCouldNotCheck(errOut, o.resErr)
	}
	o.res.Print(out, errOut)
	if o.vulnErr != nil {
		lintcheck.PrintCouldNotCheck(errOut, o.vulnErr)
	}
	for _, f := range o.vuln {
		_, _ = fmt.Fprintf(out, "vuln-scan — %s\n", f)
	}
}

// code is the exit code: 1 (a finding) over gate.Unchecked over 0.
func (o lintOutcome) code() int {
	rc := o.res.Code()
	if o.resErr != nil {
		rc = gate.Unchecked
	}
	vuln := 0
	switch {
	case o.vulnErr != nil:
		vuln = gate.Unchecked
	case len(o.vuln) > 0:
		vuln = 1
	}
	return worstLintCode(rc, vuln)
}

// lintRun checks the wiring of the linters of langs (empty: the packs of the manifest) under root
// and returns the exit code. It prints the check and is free of cobra, so init and the self test
// call it too.
func lintRun(root string, langs []lintcheck.Lang, dirs []string, forgeKind string, out, errOut io.Writer) int { // lighthouse: allow-language
	o := lintGather(root, langs, dirs, forgeKind)
	o.print(out, errOut)
	return o.code()
}

// worstLintCode keeps the lint check priority: 1 (a finding) over gate.Unchecked over 0.
func worstLintCode(a, b int) int {
	if a == 1 || b == 1 {
		return 1
	}
	return max(a, b)
}

// lintDetails is the details of `lint check --json`.
type lintDetails struct {
	Wired     []string `json:"wired,omitempty"`
	Unchecked []string `json:"unchecked,omitempty"`
}

// unchecked lists every reason something could not be checked.
func (o lintOutcome) unchecked() []string {
	reasons := slices.Clone(o.res.Unchecked)
	if o.resErr != nil {
		reasons = append(reasons, o.resErr.Error())
	}
	if o.vulnErr != nil {
		reasons = append(reasons, o.vulnErr.Error())
	}
	return reasons
}

// findings are the lint findings, then the vuln-scan ones, in the order of the text.
func (o lintOutcome) findings() []checkjson.Finding {
	var out []checkjson.Finding
	for _, f := range o.res.Findings {
		out = append(out, checkjson.Finding{Key: f.Linter, Path: f.File, Line: f.Line, Message: f.Msg})
	}
	for _, f := range o.vuln {
		out = append(out, checkjson.Finding{Key: "vuln-scan", Message: f})
	}
	return out
}

// envelope is the JSON of the outcome: a finding wins over could_not_check, as in the exit code.
func (o lintOutcome) envelope() checkjson.Envelope {
	if o.code() == gate.Unchecked {
		return checkjson.CouldNotCheck(strings.Join(o.unchecked(), "; "), nil)
	}
	var details *lintDetails
	if wired, unchecked := o.res.Wired, o.unchecked(); len(wired) > 0 || len(unchecked) > 0 {
		details = &lintDetails{Wired: wired, Unchecked: unchecked}
	}
	return checkjson.New(o.findings(), details)
}

// lintCheck is the lint check init runs after it wrote; a test replaces it.
var lintCheck = lintRun

// lintAfterInit runs the lint check on root for every installed language. It never changes the
// exit code of init and prints nothing for a fully wired repo, so init stays `No changes.` there:
// the output of the check is held back and goes to errOut, under a heading, only for exit 1 or 3,
// with a heading of its own for each: missing wiring (1) or a check that could not run (3).
// out is unused on purpose: nothing of the check may reach the stdout of init.
func lintAfterInit(root string, _, errOut io.Writer) {
	forgeKind := ""
	if lines, set, err := importsConfig("forge.kind"); err == nil && set {
		forgeKind = lines[0]
	}
	var held bytes.Buffer
	rc := lintCheck(root, nil, nil, forgeKind, &held, &held)
	if rc == 0 {
		return
	}
	heading := "lint check: some linters are not wired"
	if rc == gate.Unchecked {
		heading = "lint check: could not check"
	}
	_, _ = fmt.Fprintln(errOut, heading)
	_, _ = errOut.Write(held.Bytes())
}

// newLintCommand is `lighthouse lint check`, the gate on a linter that is not wired. Every
// failure to check, flag errors included, is exit 3, never cobra's 1 (a finding).
func newLintCommand() *cobra.Command {
	lint := &cobra.Command{
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         "lint check",
		Short:       "Gate on a linter that is not wired",
		Long:        "Exit: 0 every linter is wired | 1 a linter is not wired | 3 COULD NOT CHECK (a usage error, an unknown subcommand and a flag error included).",
		Args:        cobra.ArbitraryArgs,
		// Without RunE cobra prints the help and returns 0: a silently green gate.
		RunE: func(cmd *cobra.Command, args []string) error {
			name := "(none)"
			if len(args) > 0 {
				name = args[0]
			}
			return lintUnchecked(cmd, fmt.Errorf("unknown subcommand %s", name))
		},
	}
	var selected, dirs []string
	var asJSON bool
	check := &cobra.Command{
		Use:     "check [--lang python|go|node|shell|powershell]... [--dir PATH]...",
		Short:   "Check that the linter of each installed language is pinned, configured and run in CI",
		Long:    "Exit: 0 every linter is wired | 1 a linter is not wired | 3 COULD NOT CHECK (a usage error and a flag error included).",
		Example: "  lighthouse lint check --lang go",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return lintUncheckedJSON(cmd, fmt.Errorf("unexpected argument %q", args[0]), asJSON)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLintCheck(cmd, selected, dirs, asJSON)
		},
	}
	check.Flags().StringArrayVar(&selected, "lang", nil, "language to check: python, go, node, shell or powershell (default: the packs of the manifest)")
	check.Flags().StringArrayVar(&dirs, "dir", nil, "Node root to check (repo-relative; default: every Node root of the repository)")
	addCheckJSONFlag(check, &asJSON)
	check.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error { return lintUncheckedJSON(cmd, err, asJSON) })
	lint.SetFlagErrorFunc(check.FlagErrorFunc())
	lint.AddCommand(check)
	return lint
}

// lintUncheckedJSON is lintUnchecked that under asJSON also writes the COULD NOT CHECK envelope
// to stdout; the stderr line and the exit code do not change.
func lintUncheckedJSON(cmd *cobra.Command, err error, asJSON bool) error {
	rc := lintUnchecked(cmd, err)
	if asJSON {
		if werr := writeCheckJSON(cmd, checkjson.CouldNotCheck(err.Error(), nil)); werr != nil {
			return werr
		}
	}
	return rc
}

// lintLangs parses --lang. // lighthouse: allow-language
func lintLangs(selected []string) ([]lintcheck.Lang, error) { // lighthouse: allow-language
	var langs []lintcheck.Lang // lighthouse: allow-language
	for _, l := range selected {
		switch l {
		case "python", "go", "node", "shell", "powershell":
			langs = append(langs, lintcheck.Lang(l))
		default:
			return nil, fmt.Errorf("unknown --lang %q: use python, go, node, shell or powershell", l)
		}
	}
	return langs, nil
}

// lintForgeKind reads [forge] kind; empty when it is not set.
func lintForgeKind() (string, error) {
	lines, set, err := importsConfig("forge.kind")
	if err != nil || !set {
		return "", err
	}
	return lines[0], nil
}

func runLintCheck(cmd *cobra.Command, selected, dirs []string, asJSON bool) error {
	langs, err := lintLangs(selected) // lighthouse: allow-language
	if err != nil {
		return lintUncheckedJSON(cmd, err, asJSON)
	}
	root, err := config.RepoRoot()
	if err != nil {
		return lintUncheckedJSON(cmd, err, asJSON)
	}
	if len(langs) > 0 {
		if err := lintInstalled(root, selected); err != nil {
			return lintUncheckedJSON(cmd, err, asJSON)
		}
	}
	forgeKind, err := lintForgeKind()
	if err != nil {
		return lintUncheckedJSON(cmd, err, asJSON)
	}
	o := lintGather(root, langs, dirs, forgeKind)
	if asJSON {
		o.print(io.Discard, cmd.ErrOrStderr())
		if err := writeCheckJSON(cmd, o.envelope()); err != nil {
			return err
		}
	} else {
		o.print(cmd.OutOrStdout(), cmd.ErrOrStderr())
	}
	if rc := o.code(); rc != 0 {
		return &exitError{code: rc, err: errSilent}
	}
	return nil
}

// lintInstalled is an error when a selected language has no pack in the manifest: a language that
// is asked for but not installed is not checked, never a pass.
func lintInstalled(root string, selected []string) error {
	m, err := manifest.Read(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("--lang %s: %s is missing, no language is installed", selected[0], manifest.Path)
		}
		return err
	}
	for _, l := range selected {
		packs := []string{l}
		if l == "node" {
			packs = append(packs, "expo")
		}
		if !slices.ContainsFunc(packs, func(p string) bool { return slices.Contains(m.Packages, p) }) {
			return fmt.Errorf("--lang %s is not installed in %s", l, manifest.Path)
		}
	}
	return nil
}
