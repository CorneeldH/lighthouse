package complexity

import (
	"fmt"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"strings"

	"github.com/fzipp/gocyclo"
	"github.com/uudashr/gocognit"
)

// GoFiles keeps the .go files of tracked, without a testdata, node_modules or vendor segment.
func GoFiles(tracked []string) []string {
	var out []string
	for _, f := range tracked {
		if !strings.HasSuffix(f, ".go") || skippedPath(f) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func skippedPath(f string) bool {
	for _, seg := range strings.Split(path.Clean(f), "/") {
		if seg == "testdata" || seg == "node_modules" || seg == "vendor" {
			return true
		}
	}
	return false
}

// MeasureGo scores every function of files (paths relative to root) on both axes, also under
// the limits. Files are parsed without comments, so //nolint, //gocyclo:ignore and
// //gocognit:ignore have no effect, and without build constraints.
func MeasureGo(root string, files []string) ([]Score, error) {
	var out []Score
	for _, f := range files {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(f)), nil, 0)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f, err)
		}
		for _, s := range gocyclo.AnalyzeASTFile(file, fset, nil) {
			out = append(out, Score{LangGo, f, s.Pos.Line, s.FuncName, Cyclomatic, s.Complexity})
		}
		for _, s := range gocognit.ComplexityStats(file, fset, nil) {
			out = append(out, Score{LangGo, f, s.Pos.Line, s.FuncName, Cognitive, s.Complexity})
		}
	}
	return out, nil
}
