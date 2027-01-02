package contradiction

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// keyConstants are the values of every `key…` string constant in the package sources, read with
// go/parser so the test does not depend on the list it checks.
func keyConstants(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var out []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if spec, ok := n.(*ast.ValueSpec); ok {
				out = append(out, keyValues(t, spec)...)
			}
			return true
		})
	}
	return out
}

// keyValues are the string values of the `key…` names of spec.
func keyValues(t *testing.T, spec *ast.ValueSpec) []string {
	t.Helper()
	var out []string
	for i, id := range spec.Names {
		if !strings.HasPrefix(id.Name, "key") || i >= len(spec.Values) {
			continue
		}
		lit, ok := spec.Values[i].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}
		v, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

// Classification: behaviour. Fails if a rule key constant is not in RuleKeys (a new rule the
// model job would then report again), or RuleKeys names a key twice or one that is no constant.
func TestRuleKeysAreEveryRuleKeyConstant(t *testing.T) {
	consts := keyConstants(t)
	if len(consts) == 0 {
		t.Fatal("no key constants found")
	}
	got := RuleKeys()
	if len(slices.Compact(slices.Sorted(slices.Values(got)))) != len(got) {
		t.Fatalf("RuleKeys names a key twice: %q", got)
	}
	if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(consts))) {
		t.Fatalf("RuleKeys = %q, the key constants are %q", got, consts)
	}
}
