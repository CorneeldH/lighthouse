package cli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// stdinRow couples one function that reads stdin to the commands that reach it. Func is the
// path below internal/, a '#' and the name of the enclosing top-level function. Commands are
// command paths without "lighthouse"; Value is the agent.stdin they must carry. A row without
// commands is a function that only hands stdin on from the process (no command reads it).
type stdinRow struct {
	Func     string
	Commands []string
	Value    string
}

// stdinReaders is the coupling between the go/ast findings (every InOrStdin and os.Stdin in
// non-test code under internal/) and the commands. It is handwork on purpose: a new reader has
// no row and fails TestStdinAnnotated.
//
// vuln-scan range reaches scanGateRun but ignores the reader (its fn takes `_ io.Reader`), so
// it stays `none` and has no row. The helper requirePayload is shared by the four payload
// commands; the scan pre-push commands refuse no terminal (git always gives them a pipe).
var stdinReaders = []stdinRow{
	{Func: "cli/labels.go#confirmedPlan", Commands: []string{"labels migrate"}, Value: "prompt"},
	{Func: "cli/init.go#newInitCommand", Commands: []string{"init"}, Value: "prompt"},
	{Func: "cli/uninstall.go#newUninstallCommand", Commands: []string{"uninstall"}, Value: "prompt"},
	{Func: "cli/hook.go#newHookCommand", Commands: []string{"hook"}, Value: "payload"},
	{Func: "cli/protocol.go#newProtocolCommand", Commands: []string{"protocol parse-header"}, Value: "payload"},
	{Func: "cli/turnroots.go#newTurnRootsCommand", Commands: []string{"turn-roots"}, Value: "payload"},
	{Func: "cli/prbodygate.go#newPrBodyGateCommand", Commands: []string{"pr-body-gate"}, Value: "payload"},
	{Func: "cli/payload_stdin.go#requirePayload", Commands: []string{"hook", "protocol parse-header", "turn-roots", "pr-body-gate"}, Value: "payload"},
	{Func: "cli/secret_scan.go#scanGateRun", Commands: []string{"secret-scan pre-push", "vuln-scan pre-push"}, Value: "payload"},
	{Func: "cli/root.go#Execute", Commands: nil, Value: ""},
	{Func: "gate/gate.go#run", Commands: []string{"gate go", "gate node"}, Value: "passthrough"},
}

// stdinFinding is one use of stdin in the source.
type stdinFinding struct {
	Func string
	Pos  token.Position
}

func isStdinSelector(n ast.Node) bool {
	sel, ok := n.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if sel.Sel.Name == "InOrStdin" {
		return true
	}
	x, isIdent := sel.X.(*ast.Ident)
	return isIdent && x.Name == "os" && sel.Sel.Name == "Stdin"
}

// findingsInFile lists the stdin uses of one file, with the enclosing top-level function.
func findingsInFile(fset *token.FileSet, file *ast.File, rel string) []stdinFinding {
	var out []stdinFinding
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if isStdinSelector(n) {
				out = append(out, stdinFinding{Func: rel + "#" + fn.Name.Name, Pos: fset.Position(n.Pos())})
			}
			return true
		})
	}
	return out
}

// stdinFindings parses the non-test files below internal/, skipping testdata directories.
func stdinFindings(t *testing.T) []stdinFinding {
	t.Helper()
	root := filepath.Join("..", "..", "internal")
	var out []stdinFinding
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, perr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if perr != nil {
			return perr
		}
		rel, rerr := filepath.Rel(filepath.Join("..", "..", "internal"), path)
		if rerr != nil {
			return rerr
		}
		out = append(out, findingsInFile(fset, file, filepath.ToSlash(rel))...)
		return nil
	})
	if err != nil {
		t.Fatalf("scan internal/: %v", err)
	}
	return out
}

// stdinFindingProblems fails a finding without a row and a row without a finding.
func stdinFindingProblems(findings []stdinFinding, rows []stdinRow) []string {
	var problems []string
	rowFuncs := map[string]bool{}
	for _, r := range rows {
		rowFuncs[r.Func] = true
	}
	found := map[string]bool{}
	for _, f := range findings {
		found[f.Func] = true
		if !rowFuncs[f.Func] {
			problems = append(problems, fmt.Sprintf("%s: stdin use in %s has no row in stdinReaders (a new stdin reader)", f.Pos, f.Func))
		}
	}
	for _, r := range rows {
		if !found[r.Func] {
			problems = append(problems, fmt.Sprintf("row %s has no stdin use in the source", r.Func))
		}
	}
	return problems
}

var stdinValues = map[string]bool{"payload": true, "prompt": true, "passthrough": true}

// stdinRowProblems checks the rows against the annotations of the command tree.
func stdinRowProblems(annotations map[string]string, rows []stdinRow) []string {
	var problems []string
	expected := map[string]string{}
	for _, r := range rows {
		if len(r.Commands) > 0 {
			problems = append(problems, stdinOneRowProblems(annotations, expected, r)...)
		}
	}
	return append(problems, stdinOrphanProblems(annotations, expected)...)
}

// stdinOneRowProblems checks the commands of one row and records what they must carry.
func stdinOneRowProblems(annotations, expected map[string]string, r stdinRow) []string {
	var problems []string
	if !stdinValues[r.Value] {
		problems = append(problems, fmt.Sprintf("row %s: value %q is not payload, prompt or passthrough", r.Func, r.Value))
	}
	for _, path := range r.Commands {
		if prev, ok := expected[path]; ok && prev != r.Value {
			problems = append(problems, fmt.Sprintf("command %q: rows disagree (%s and %s)", path, prev, r.Value))
		}
		expected[path] = r.Value
		got, known := annotations[path]
		switch {
		case !known:
			problems = append(problems, fmt.Sprintf("row %s: command %q is not in the command tree", r.Func, path))
		case got != r.Value:
			problems = append(problems, fmt.Sprintf("row %s: command %q has agent.stdin %q, want %q", r.Func, path, got, r.Value))
		}
	}
	return problems
}

// stdinOrphanProblems fails a command with agent.stdin that is in no row.
func stdinOrphanProblems(annotations, expected map[string]string) []string {
	var problems []string
	for path, got := range annotations {
		if _, ok := expected[path]; got != "" && !ok {
			problems = append(problems, fmt.Sprintf("command %q has agent.stdin %q but is in no row", path, got))
		}
	}
	return problems
}

// stdinAnnotations maps every command path to its agent.stdin value ("" when it has none).
func stdinAnnotations() map[string]string {
	root := NewRoot(strings.NewReader(""), io.Discard, io.Discard)
	out := map[string]string{}
	for _, c := range inventoryCommands(root) {
		out[invPath(root, c)] = c.Annotations[annStdin]
	}
	return out
}

func TestStdinAnnotated(t *testing.T) {
	problems := stdinFindingProblems(stdinFindings(t), stdinReaders)
	problems = append(problems, stdinRowProblems(stdinAnnotations(), stdinReaders)...)
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}
