package hook

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// nextExempt names the wrapper functions ("package.func") whose body calls hook.Block with a
// builder's text; the callers of the wrapper carry the Next paragraph, the runtime layer checks it.
var nextExempt = map[string]bool{"commitgate.block": true}

// TestBlockMessagesEndInNext: every hook.Block and hook.BlockTagged message in a core hook ends in
// a "\nNext: " paragraph, so a block always says what to do next.
func TestBlockMessagesEndInNext(t *testing.T) {
	for _, dir := range []string{"../hooks", "../commitgate", "../codelang"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		fset := token.NewFileSet()
		var files []*ast.File
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
			if err != nil {
				t.Fatalf("parse %s/%s: %v", dir, name, err)
			}
			files = append(files, f)
		}
		consts := map[string]string{}
		for _, f := range files {
			collectConsts(f, consts)
		}
		for _, f := range files {
			for _, msg := range nextErrors(fset, f, consts) {
				t.Error(msg)
			}
		}
	}
}

// collectConsts adds the string consts of file (name to value) that are literals or + chains of
// literals and earlier consts.
func collectConsts(file *ast.File, consts map[string]string) {
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names {
				if i >= len(vs.Values) {
					continue
				}
				if s, ok := constString(vs.Values[i], consts); ok {
					consts[name.Name] = s
				}
			}
		}
	}
}

func constString(e ast.Expr, consts map[string]string) (string, bool) {
	ops := flatten(e)
	var b strings.Builder
	for _, op := range ops {
		s, ok := operand(op, consts)
		if !ok {
			return "", false
		}
		b.WriteString(s)
	}
	return b.String(), true
}

// flatten returns the operands of a + chain, in order.
func flatten(e ast.Expr) []ast.Expr {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return flatten(x.X)
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return append(flatten(x.X), flatten(x.Y)...)
		}
	}
	return []ast.Expr{e}
}

func operand(e ast.Expr, consts map[string]string) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(x.Value)
		return s, err == nil
	case *ast.Ident:
		s, ok := consts[x.Name]
		return s, ok
	}
	return "", false
}

// nextTail is the constant tail of arg: the trailing operands of its + chain that are string
// literals or package consts, joined. ok is false when the last operand is not constant.
func nextTail(fset *token.FileSet, file *ast.File, consts map[string]string, arg ast.Expr) (tail string, ok bool) {
	ops := flatten(arg)
	for i := len(ops) - 1; i >= 0; i-- {
		s, isConst := operand(ops[i], consts)
		if !isConst {
			break
		}
		tail = s + tail
	}
	return tail, tail != ""
}

func endsInNext(tail string) bool {
	i := strings.LastIndex(tail, "\nNext: ")
	return i >= 0 && !strings.Contains(tail[i+1:], "\n\n")
}

// nextErrors reports each hook.Block / hook.BlockTagged call in file whose message does not end in
// a Next paragraph. Calls inside an exempt wrapper function are skipped.
func nextErrors(fset *token.FileSet, file *ast.File, consts map[string]string) []string {
	var out []string
	for _, decl := range file.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil && nextExempt[file.Name.Name+"."+fd.Name.Name] {
			continue
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok || x.Name != "hook" {
				return true
			}
			idx := -1
			switch sel.Sel.Name {
			case "Block":
				idx = 1
			case "BlockTagged":
				idx = 0
			default:
				return true
			}
			if idx >= len(call.Args) {
				return true
			}
			tail, _ := nextTail(fset, file, consts, call.Args[idx])
			if !endsInNext(tail) {
				out = append(out, fset.Position(call.Pos()).String()+": hook."+sel.Sel.Name+" message does not end in a \\nNext: paragraph")
			}
			return true
		})
	}
	return out
}

func parseSrc(t *testing.T, src string) (*token.FileSet, *ast.File, map[string]string) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	consts := map[string]string{}
	collectConsts(f, consts)
	return fset, f, consts
}

func TestNextTailRejectsMissing(t *testing.T) {
	fset, f, c := parseSrc(t, "package p\nconst m = \"a\\nb\\n\"\nfunc g() { hook.Block(r, m) }\n")
	if got := nextErrors(fset, f, c); len(got) != 1 {
		t.Fatalf("want 1 error, got %v", got)
	}
}

func TestNextTailRejectsMidText(t *testing.T) {
	fset, f, c := parseSrc(t, "package p\nfunc g() { hook.Block(r, \"\\nNext: x\\n\\n\"+\"more\") }\n")
	if got := nextErrors(fset, f, c); len(got) != 1 {
		t.Fatalf("want 1 error, got %v", got)
	}
}

func TestNextTailRejectsVariable(t *testing.T) {
	fset, f, c := parseSrc(t, "package p\nfunc g() { hook.Block(r, stderr) }\n")
	if got := nextErrors(fset, f, c); len(got) != 1 {
		t.Fatalf("want 1 error, got %v", got)
	}
}

func TestNextTailAcceptsConst(t *testing.T) {
	fset, f, c := parseSrc(t, "package p\nconst m = \"a\\n\\nNext: do b.\\n\"\nfunc g() { hook.Block(r, m) }\n")
	if got := nextErrors(fset, f, c); len(got) != 0 {
		t.Fatalf("want ok, got %v", got)
	}
}

func TestNextTailAcceptsConcat(t *testing.T) {
	fset, f, c := parseSrc(t, "package p\nfunc g() { hook.Block(r, \"x\"+v+\"\\n\"+\"Next: y\\n\") }\n")
	if got := nextErrors(fset, f, c); len(got) != 0 {
		t.Fatalf("want ok, got %v", got)
	}
}

func TestNextTailBlockTaggedUsesFirstArg(t *testing.T) {
	fset, f, c := parseSrc(t, "package p\nfunc g() { hook.BlockTagged(b.String()+\"\\nNext: y\\n\", used...) }\n")
	if got := nextErrors(fset, f, c); len(got) != 0 {
		t.Fatalf("want ok, got %v", got)
	}
}

func TestSelectorOtherThanHookIgnored(t *testing.T) {
	fset, f, c := parseSrc(t, "package p\nfunc g() { g.Block(r, \"no next\") }\n")
	if got := nextErrors(fset, f, c); len(got) != 0 {
		t.Fatalf("want ignored, got %v", got)
	}
}

func TestWrapperExemptionOnlyForCommitgateBlock(t *testing.T) {
	fset, f, c := parseSrc(t, "package commitgate\nfunc block(r R, b *strings.Builder) { hook.Block(r, b.String()) }\n")
	if got := nextErrors(fset, f, c); len(got) != 0 {
		t.Fatalf("commitgate.block must be exempt, got %v", got)
	}
	fset, f, c = parseSrc(t, "package commitgate\nfunc other(r R, b *strings.Builder) { hook.Block(r, b.String()) }\n")
	if got := nextErrors(fset, f, c); len(got) != 1 {
		t.Fatalf("other function must fail, got %v", got)
	}
	fset, f, c = parseSrc(t, "package hooks\nfunc block(r R, b *strings.Builder) { hook.Block(r, b.String()) }\n")
	if got := nextErrors(fset, f, c); len(got) != 1 {
		t.Fatalf("block outside commitgate must fail, got %v", got)
	}
}
