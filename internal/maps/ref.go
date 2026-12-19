package maps

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/orderedjson"
)

const (
	fieldPath   = "path"
	fieldSymbol = "symbol"
	githubHost  = "github.com"
	goExt       = ".go"
	pyExt       = ".py"
)

// Ref points at a file or directory, optionally at a symbol or anchor text inside it.
type Ref struct {
	Path, Symbol string
}

// Refs reads a ref object {path, symbol?} or a list of them.
func Refs(v any) ([]Ref, error) {
	if list, ok := v.([]any); ok {
		if len(list) == 0 {
			return nil, fmt.Errorf("ref is an empty list")
		}
		out := make([]Ref, 0, len(list))
		for _, e := range list {
			r, err := refOf(e)
			if err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, nil
	}
	r, err := refOf(v)
	if err != nil {
		return nil, err
	}
	return []Ref{r}, nil
}

func refOf(v any) (Ref, error) {
	switch v.(type) {
	case *orderedjson.Object, map[string]any:
	default:
		return Ref{}, fmt.Errorf("ref is not an object")
	}
	p, ok := fieldOf(v, fieldPath)
	path, isStr := p.(string)
	if !ok || !isStr || path == "" {
		return Ref{}, fmt.Errorf("ref has no %q", fieldPath)
	}
	sym, err := symbolOf(v)
	return Ref{Path: path, Symbol: sym}, err
}

// symbolOf reads the optional symbol of a ref object; a non-string value is an error.
func symbolOf(v any) (string, error) {
	s, has := fieldOf(v, fieldSymbol)
	if !has {
		return "", nil
	}
	sym, ok := s.(string)
	if !ok {
		return "", fmt.Errorf("ref %q is not a string", fieldSymbol)
	}
	return sym, nil
}

// RepoPath turns a blob URL of slug (any branch) into a repo path. A plain
// path is returned unchanged; a URL of another host or repository is an error.
func RepoPath(path, slug string) (string, error) {
	if !strings.Contains(path, "://") {
		return path, nil
	}
	u, err := url.Parse(path)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	prefix := "/" + slug + "/blob/"
	if u.Host != githubHost || !strings.HasPrefix(u.Path, prefix) {
		return "", fmt.Errorf("%s: not a blob URL of %s", path, slug)
	}
	_, rest, ok := strings.Cut(strings.TrimPrefix(u.Path, prefix), "/")
	if !ok || rest == "" {
		return "", fmt.Errorf("%s: blob URL has no file path", path)
	}
	return rest, nil
}

// Resolve checks that the ref holds under root. The error text is the problem.
func Resolve(root string, r Ref, slug string) error {
	rel, err := RepoPath(r.Path, slug)
	if err != nil {
		return err
	}
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		return fmt.Errorf("path %s is outside the repository", rel)
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(full)
	if err != nil {
		return fmt.Errorf("path %s does not exist", rel)
	}
	if r.Symbol == "" {
		return nil
	}
	switch {
	case info.IsDir() || filepath.Ext(rel) == goExt:
		return resolveGo(full, rel, r.Symbol)
	case filepath.Ext(rel) == pyExt:
		return resolvePython(full, rel, r.Symbol)
	}
	return resolveAnchor(full, rel, r.Symbol)
}

func goFiles(full string) ([]string, error) {
	info, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{full}, nil
	}
	// os.ReadDir, not filepath.Glob: a glob character in full (a backslash, `[`) breaks the pattern.
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, goExt) && !strings.HasSuffix(name, "_test.go") {
			out = append(out, filepath.Join(full, name))
		}
	}
	return out, nil
}

func resolveGo(full, rel, symbol string) error {
	files, err := goFiles(full)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	for _, f := range files {
		file, err := parser.ParseFile(fset, f, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("path %s: %w", rel, err)
		}
		if goDeclares(file, symbol) {
			return nil
		}
	}
	return fmt.Errorf("symbol %s not found in %s", symbol, rel)
}

func goDeclares(file *ast.File, symbol string) bool {
	for _, d := range file.Decls {
		if declName(d) == symbol {
			return true
		}
		if gd, ok := d.(*ast.GenDecl); ok && specHas(gd, symbol) {
			return true
		}
	}
	return false
}

// declName names a func or method declaration: "Name" or "Type.Method".
func declName(d ast.Decl) string {
	fd, ok := d.(*ast.FuncDecl)
	if !ok {
		return ""
	}
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	return recvName(fd.Recv.List[0].Type) + "." + fd.Name.Name
}

func recvName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return recvName(t.X)
	case *ast.IndexExpr:
		return recvName(t.X)
	case *ast.IndexListExpr:
		return recvName(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}

func specHas(gd *ast.GenDecl, symbol string) bool {
	for _, s := range gd.Specs {
		switch sp := s.(type) {
		case *ast.TypeSpec:
			if sp.Name.Name == symbol {
				return true
			}
		case *ast.ValueSpec:
			for _, n := range sp.Names {
				if n.Name == symbol {
					return true
				}
			}
		}
	}
	return false
}

func readLines(full string) ([]string, error) {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	return strings.Split(string(data), "\n"), nil
}

func resolvePython(full, rel, symbol string) error {
	lines, err := readLines(full)
	if err != nil {
		return err
	}
	if !pySymbol(lines, symbol) {
		return fmt.Errorf("symbol %s not found in %s", symbol, rel)
	}
	return nil
}

func pySymbol(lines []string, symbol string) bool {
	class, method, isMethod := strings.Cut(symbol, ".")
	if !isMethod {
		return pyFind(lines, regexp.MustCompile(`^(?:(?:async\s+)?def|class)\s+`+regexp.QuoteMeta(symbol)+`\b`))
	}
	body := pyClassBody(lines, class)
	return pyFind(body, regexp.MustCompile(`^\s+(?:async\s+)?def\s+`+regexp.QuoteMeta(method)+`\b`))
}

func pyFind(lines []string, re *regexp.Regexp) bool {
	for _, l := range lines {
		if re.MatchString(l) {
			return true
		}
	}
	return false
}

// pyClassBody returns the lines inside the top-level class: up to the next line at indent 0.
func pyClassBody(lines []string, class string) []string {
	head := regexp.MustCompile(`^class\s+` + regexp.QuoteMeta(class) + `\b`)
	for i, l := range lines {
		if !head.MatchString(l) {
			continue
		}
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if lines[j] != "" && lines[j][0] != ' ' && lines[j][0] != '\t' {
				end = j
				break
			}
		}
		return lines[i+1 : end]
	}
	return nil
}

func resolveAnchor(full, rel, anchor string) error {
	lines, err := readLines(full)
	if err != nil {
		return err
	}
	n := 0
	for _, l := range lines {
		if strings.Contains(l, anchor) {
			n++
		}
	}
	switch n {
	case 1:
		return nil
	case 0:
		return fmt.Errorf("anchor %q not found in %s", anchor, rel)
	}
	return fmt.Errorf("anchor %q is on %d lines in %s, want 1", anchor, n, rel)
}
