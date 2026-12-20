// Package importparse reads the imports of source files, shared by the checks that need them.
package importparse

import (
	"go/parser"
	"go/token"
	"strconv"
)

// Import is one import of a source file.
type Import struct {
	File string // slash-separated path, as given by the caller
	Line int
	Path string
}

// GoFile lists the imports of one Go source file, build constraints ignored. rel becomes
// Import.File. A file that does not parse has none.
func GoFile(rel string, src []byte) []Import {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, rel, src, parser.ImportsOnly)
	if err != nil || f == nil {
		return nil
	}
	var out []Import
	for _, spec := range f.Imports {
		p, unquoteErr := strconv.Unquote(spec.Path.Value)
		if unquoteErr != nil {
			continue
		}
		out = append(out, Import{File: rel, Line: fset.Position(spec.Path.Pos()).Line, Path: p})
	}
	return out
}
