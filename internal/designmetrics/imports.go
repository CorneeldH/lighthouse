package designmetrics

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/importparse"
)

// rootDir is the repo root as path.Dir gives it.
const rootDir = "."

// importsTop is the number of violations per contract in the detail.
const importsTop = 5

// Contract kinds.
const (
	kindLayers    = "layers"
	kindForbidden = "forbidden"
)

var (
	jsExts       = []string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx"} // the JavaScript ones first
	tsExts       = []string{".ts", ".tsx"}
	goModuleRe   = regexp.MustCompile(`(?m)^module\s+"?([^\s"]+)"?`)
	pyRootPrefix = []string{"", "src"} // where an absolute Python module is looked up
)

// Imports counts the imports that break a contract of o.Cfg.Contracts.
type Imports struct{}

// importEdge is one import resolved to a repo-relative target that exists in the tree.
type importEdge struct {
	file   string
	line   int
	target string
}

// goModule is the module path of one go.mod and the repo-relative directory it lies in.
type goModule struct{ path, dir string }

// treeIndex is what lies in the whole tree: every file and every directory.
type treeIndex struct{ files, dirs map[string]bool }

// Name returns the axis name.
func (Imports) Name() string { return importsAxis }

// Measure reads the Go, JS/TS and Python files under o.SearchDirs at o.Tree.SHA and counts per
// contract the imports that break it. go.mod and the existence of a target come from the whole
// tree, so a target outside SearchDirs still resolves. Without contracts there is no value.
func (Imports) Measure(ctx context.Context, o Options) (Result, error) {
	if len(o.Cfg.Contracts) == 0 {
		return Result{Axis: importsAxis, Status: StatusNoContracts}, nil
	}
	sizes, err := treeSizes(ctx, o)
	if err != nil {
		return Result{}, err
	}
	idx := newTreeIndex(sizes)
	modules, err := goModules(ctx, o, sizes)
	if err != nil {
		return Result{}, err
	}
	contents, err := showFiles(ctx, o, sourcePaths(sizes, o.SearchDirs))
	if err != nil {
		return Result{}, err
	}
	edges := resolveImports(contents, modules, idx)
	return importsResult(o.Cfg.Contracts, edges, idx), nil
}

func newTreeIndex(sizes map[string]int) treeIndex {
	idx := treeIndex{files: map[string]bool{}, dirs: map[string]bool{}}
	for p := range sizes {
		idx.files[p] = true
		for d := path.Dir(p); d != rootDir; d = path.Dir(d) {
			idx.dirs[d] = true
		}
	}
	return idx
}

// goModules reads the module path of every go.mod in the whole tree.
func goModules(ctx context.Context, o Options, sizes map[string]int) ([]goModule, error) {
	var paths []string
	for p := range sizes {
		if path.Base(p) == "go.mod" {
			paths = append(paths, p)
		}
	}
	files, err := showFiles(ctx, o, paths)
	if err != nil {
		return nil, err
	}
	var mods []goModule
	for p, content := range files {
		if m := goModuleRe.FindStringSubmatch(content); m != nil {
			mods = append(mods, goModule{path: m[1], dir: path.Dir(p)})
		}
	}
	slices.SortFunc(mods, func(a, b goModule) int {
		if c := strings.Compare(a.path, b.path); c != 0 {
			return c
		}
		return strings.Compare(a.dir, b.dir)
	})
	return mods, nil
}

// sourcePaths lists the Go, JS/TS and Python files under dirs that are small enough to read.
func sourcePaths(sizes map[string]int, dirs []string) []string {
	var out []string
	for p, size := range sizes {
		if size <= maxCountableBytes && underSearchDirs(p, dirs) && isImportSource(p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

func isImportSource(p string) bool {
	ext := path.Ext(p)
	return ext == ".go" || ext == ".py" || slices.Contains(jsExts, ext)
}

// resolveImports resolves the imports of every file to targets in the tree; an import that
// resolves to nothing in the tree is dropped.
func resolveImports(contents map[string]string, modules []goModule, idx treeIndex) []importEdge {
	var edges []importEdge
	for file, src := range contents {
		for _, e := range fileImports(file, src, modules, idx) {
			if e.target != "" {
				edges = append(edges, e)
			}
		}
	}
	return edges
}

func fileImports(file, src string, modules []goModule, idx treeIndex) []importEdge {
	var out []importEdge
	switch path.Ext(file) {
	case ".go":
		for _, imp := range importparse.GoFile(file, []byte(src)) {
			out = append(out, importEdge{file, imp.Line, goTarget(file, imp.Path, modules, idx)})
		}
	case ".py":
		for _, imp := range pyImports(src) {
			for _, t := range pyTargets(file, imp, idx) {
				out = append(out, importEdge{file, imp.Line, t})
			}
		}
	default:
		for _, imp := range jsImports(src) {
			out = append(out, importEdge{file, imp.Line, jsTarget(file, imp.Spec, idx)})
		}
	}
	return out
}

// goTarget maps an import path of file to the repo-relative directory of the module whose path is
// its longest prefix; of modules with the same path, the one that holds file wins, then the smallest
// directory. An import outside every module, or of a directory not in the tree, gives "".
func goTarget(file, importPath string, modules []goModule, idx treeIndex) string {
	best := -1
	for i, m := range modules {
		if (importPath == m.path || strings.HasPrefix(importPath, m.path+"/")) && (best < 0 || betterModule(file, m, modules[best])) {
			best = i
		}
	}
	if best < 0 {
		return ""
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(importPath, modules[best].path), "/")
	return existing(path.Join(modules[best].dir, rest), idx)
}

// betterModule reports whether a beats b for file: a longer module path, else a module directory
// that holds file, else the smaller directory.
func betterModule(file string, a, b goModule) bool {
	if len(a.path) != len(b.path) {
		return len(a.path) > len(b.path)
	}
	if ina, inb := holds(a.dir, file), holds(b.dir, file); ina != inb {
		return ina
	}
	return a.dir < b.dir
}

// holds reports whether directory dir (the repo root is ".") holds file.
func holds(dir, file string) bool { return dir == rootDir || inDir(file, dir) }

// jsTarget resolves a relative specifier against the directory of file: the file itself, the file
// with a JS/TS extension, or a directory.
func jsTarget(file, spec string, idx treeIndex) string {
	p := path.Join(path.Dir(file), spec)
	if p == ".." || strings.HasPrefix(p, "../") {
		return ""
	}
	if idx.files[p] {
		return p
	}
	for _, ext := range jsExts {
		if idx.files[p+ext] {
			return p + ext
		}
	}
	if base, ok := cutJSExt(p); ok {
		for _, ext := range tsExts {
			if idx.files[base+ext] {
				return base + ext
			}
		}
	}
	return existing(p, idx)
}

// cutJSExt strips a JavaScript extension from p. A TS source imports its sibling gh.ts as
// './gh.js' (NodeNext), so a missing .js/.jsx/.mjs/.cjs target is retried with the TS extensions.
func cutJSExt(p string) (string, bool) {
	ext := path.Ext(p)
	if slices.Contains(jsExts[:4], ext) {
		return strings.TrimSuffix(p, ext), true
	}
	return "", false
}

// pyTargets resolves a Python import. For `from m import a, b` each name is tried as the submodule
// m.a first (a file a.py or a directory); a name that is no submodule falls back to m itself.
func pyTargets(file string, imp rawImport, idx treeIndex) []string {
	if imp.Names == "" {
		return []string{pyTarget(file, imp, idx)}
	}
	var out []string
	fallback := false
	for _, name := range strings.Split(imp.Names, ",") {
		sub := imp
		sub.Spec = imp.Spec + "." + name
		if strings.HasSuffix(imp.Spec, ".") {
			sub.Spec = imp.Spec + name
		}
		if t := pyTarget(file, sub, idx); t != "" {
			out = append(out, t)
		} else {
			fallback = true
		}
	}
	if fallback {
		out = append(out, pyTarget(file, imp, idx))
	}
	return out
}

// pyTarget resolves a module: a relative one against the package of file (one dot is its own
// directory, each further dot one up; a path above the repo root is never in the tree, so it drops), an absolute one under the
// directory of its first segment, looked up from the repo root and then from src/.
func pyTarget(file string, imp rawImport, idx treeIndex) string {
	if imp.Relative {
		rest := strings.TrimLeft(imp.Spec, ".")
		up := strings.Repeat("../", len(imp.Spec)-len(rest)-1)
		return pyModule(path.Join(path.Dir(file), up, strings.ReplaceAll(rest, ".", "/")), idx)
	}
	first, _, _ := strings.Cut(imp.Spec, ".")
	for _, root := range pyRootPrefix {
		if existing(path.Join(root, first), idx) == "" && !idx.files[path.Join(root, first+".py")] {
			continue
		}
		if t := pyModule(path.Join(root, strings.ReplaceAll(imp.Spec, ".", "/")), idx); t != "" {
			return t
		}
	}
	return ""
}

// pyModule is p as a module file when p.py exists, else p when it is a directory, else "".
func pyModule(p string, idx treeIndex) string {
	if idx.files[p+".py"] {
		return p + ".py"
	}
	return existing(p, idx)
}

// existing is p when it is a directory or file of the tree, else "". The repo root is "".
func existing(p string, idx treeIndex) string {
	if p != rootDir && (idx.dirs[p] || idx.files[p]) {
		return p
	}
	return ""
}

// inDir reports whether p is dir or lies under it.
func inDir(p, dir string) bool { return p == dir || strings.HasPrefix(p, dir+"/") }

// deepest returns the index of the deepest of dirs that holds p, or -1.
func deepest(p string, dirs []string) int {
	best := -1
	for i, d := range dirs {
		if inDir(p, d) && (best < 0 || len(d) > len(dirs[best])) {
			best = i
		}
	}
	return best
}

// breaks reports whether e breaks c. Layers run top to bottom: a layer imports only layers later in
// the list (below it) or itself, so an import of an earlier layer breaks the contract. Forbidden: a
// file whose deepest directory among From and To is a From directory imports a target whose deepest
// one is a To directory. A file or target in no layer or directory never breaks a contract.
func breaks(c Contract, e importEdge) bool {
	switch c.Kind {
	case kindLayers:
		from, to := deepest(e.file, c.Layers), deepest(e.target, c.Layers)
		return from >= 0 && to >= 0 && to < from
	case kindForbidden:
		dirs := append(slices.Clone(c.From), c.To...)
		from, to := deepest(e.file, dirs), deepest(e.target, dirs)
		return from >= 0 && from < len(c.From) && to >= len(c.From)
	}
	return false
}

// missingPaths is a detail line for each directory of c that is not in the tree: such a contract
// measures 0 forever, which the detail shows without changing the value.
func missingPaths(c Contract, idx treeIndex) []string {
	var out []string
	for _, p := range slices.Concat(c.Layers, c.From, c.To) {
		if existing(p, idx) == "" {
			out = append(out, fmt.Sprintf("%s: pad %s bestaat niet", c.Name, p))
		}
	}
	return out
}

// importsResult counts per contract, the head being the sum over all contracts.
func importsResult(contracts []Contract, edges []importEdge, idx treeIndex) Result {
	slices.SortFunc(edges, func(a, b importEdge) int {
		if c := strings.Compare(a.file, b.file); c != 0 {
			return c
		}
		if a.line != b.line {
			return a.line - b.line
		}
		return strings.Compare(a.target, b.target)
	})
	total := 0.0
	res := Result{Axis: importsAxis, Status: StatusMeasured, Head: &total}
	for _, c := range contracts {
		var broken []importEdge
		for _, e := range edges {
			if breaks(c, e) {
				broken = append(broken, e)
			}
		}
		n := float64(len(broken))
		total += n
		res.Scores = append(res.Scores, Score{Name: nameImportViolations, Dimension: c.Name, Value: &n})
		res.Detail = append(res.Detail, fmt.Sprintf("%s: %d", c.Name, len(broken)))
		for _, e := range broken[:min(importsTop, len(broken))] {
			res.Detail = append(res.Detail, fmt.Sprintf("%s:%d → %s", e.file, e.line, e.target))
		}
		res.Detail = append(res.Detail, missingPaths(c, idx)...)
	}
	return res
}
