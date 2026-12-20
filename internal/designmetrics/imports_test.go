package designmetrics

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	scoreImportViolations = "design.imports.violations"
	goModRoot             = "module example.com/m\n\ngo 1.22\n"
	contractLayers        = "lagen"
	contractForbidden     = "store kent de forge niet"
	fileGoMod             = "go.mod"
	fileCliMain           = "cli/main.go"
	fileStoreA            = "store/a.go"
	fileDispatch          = "dispatch/q.go"
	fileForgeGH           = "forge/gh.go"
	fileForgePy           = "forge/gh.py"
	pyConst               = "X = 1\n"
	fileStoreRelPy        = "store/rel.py"
	fileSrcStoreDBPy      = "src/app/store/db.py"
)

var importLayers = Contract{Name: contractLayers, Kind: "layers", Layers: []string{"cli", "dispatch", "store"}}

func goFile(pkg string, imports ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	for _, imp := range imports {
		fmt.Fprintf(&b, "import _ %q\n", imp)
	}
	return b.String()
}

// measureImports commits files and measures the imports axis with contracts over searchDirs.
func measureImports(t *testing.T, files map[string]string, searchDirs []string, contracts ...Contract) Result {
	t.Helper()
	rig := designmetricstest.NewRig(t)
	rig.Commit(time.Date(2026, time.May, 1, 9, 0, 0, 0, time.UTC), "tree", files)
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	tree, err := ResolveTree(context.Background(), g, designmetricstest.Branch)
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Contracts = contracts
	res, err := Imports{}.Measure(context.Background(), Options{Cfg: cfg, SearchDirs: searchDirs, Tree: tree, Git: g})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// violations returns the score of contract name.
func violations(t *testing.T, res Result, name string) float64 {
	t.Helper()
	for _, s := range res.Scores {
		if s.Name == scoreImportViolations && s.Dimension == name && s.Value != nil {
			return *s.Value
		}
	}
	t.Fatalf("no score for contract %q in %+v", name, res.Scores)
	return 0
}

func TestGoLayersViolation(t *testing.T) {
	// The list runs top to bottom: cli may import store, store may not import cli.
	res := measureImports(t, map[string]string{
		fileGoMod:        goModRoot,
		fileCliMain:      goFile("cli", "example.com/m/store"),
		"store/db.go":    goFile("store", "example.com/m/cli"),
		"store/same.go":  goFile("store", "example.com/m/store/sub"),
		"store/sub/x.go": goFile("sub"),
	}, nil, importLayers)
	if res.Axis != importsAxis || res.Status != StatusMeasured {
		t.Fatalf("axis/status = %q/%q", res.Axis, res.Status)
	}
	if got := violations(t, res, contractLayers); got != 1 {
		t.Errorf("violations = %v, want 1 (store → cli only)", got)
	}
	if !slices.Contains(res.Detail, "store/db.go:3 → cli") {
		t.Errorf("detail = %q, want the line store/db.go:3 → cli", res.Detail)
	}
}

func TestGoLayersUsesWholeTreeGoMod(t *testing.T) {
	// go.mod and the import targets lie outside SearchDirs; they still resolve.
	res := measureImports(t, map[string]string{
		fileGoMod:              goModRoot,
		"internal/store/db.go": goFile("store", "example.com/m/internal/cli"),
		"internal/cli/main.go": goFile("cli"),
	}, []string{"internal/store"}, Contract{Name: contractLayers, Kind: "layers", Layers: []string{"internal/cli", "internal/store"}})
	if got := violations(t, res, contractLayers); got != 1 {
		t.Errorf("violations = %v, want 1", got)
	}
}

func TestGoNestedModuleLongestPrefixWins(t *testing.T) {
	// Through the root module the import would be tooling/cli, which does not exist.
	res := measureImports(t, map[string]string{
		fileGoMod:           goModRoot,
		"tools/go.mod":      "module example.com/m/tooling\n",
		"tools/store/a.go":  goFile("store", "example.com/m/tooling/cli"),
		"tools/cli/main.go": goFile("cli"),
	}, nil, Contract{Name: contractLayers, Kind: "layers", Layers: []string{"tools/cli", "tools/store"}})
	if got := violations(t, res, contractLayers); got != 1 {
		t.Errorf("violations = %v, want 1", got)
	}
}

func TestGoForbiddenViolation(t *testing.T) {
	res := measureImports(t, map[string]string{
		fileGoMod:        goModRoot,
		"store/db.go":    goFile("store", "example.com/m/forge", "example.com/m/cli"),
		fileCliMain:      goFile("cli", "example.com/m/forge"),
		fileForgeGH:      goFile("forge", "example.com/m/forge/sub"),
		"forge/sub/s.go": goFile("sub"),
	}, nil, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"store"}, To: []string{"forge"}})
	if got := violations(t, res, contractForbidden); got != 1 {
		t.Errorf("violations = %v, want 1 (store → forge only; forge → forge is not from store)", got)
	}
}

func TestTSForbiddenViolation(t *testing.T) {
	res := measureImports(t, map[string]string{
		"src/store/db.ts":   "import { gh } from '../forge/gh'\nimport react from 'react'\nimport { u } from './util'\n",
		"src/store/util.ts": "export const u = 1\n",
		"src/forge/gh.ts":   "export const gh = 1\n",
	}, nil, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"src/store"}, To: []string{"src/forge"}})
	if got := violations(t, res, contractForbidden); got != 1 {
		t.Errorf("violations = %v, want 1", got)
	}
	if !slices.Contains(res.Detail, "src/store/db.ts:1 → src/forge/gh.ts") {
		t.Errorf("detail = %q", res.Detail)
	}
}

func TestTSLayersViolation(t *testing.T) {
	res := measureImports(t, map[string]string{
		"web/store/db.tsx":   "import { c } from '../cli'\nimport { m } from '../missing/x'\n",
		"web/cli/index.ts":   "import { db } from '../store/db'\n",
		"web/dispatch/q.mjs": "export const q = require('./../cli/index.ts')\n",
	}, nil, Contract{Name: contractLayers, Kind: "layers", Layers: []string{"web/cli", "web/dispatch", "web/store"}})
	// store → cli (a directory) and dispatch → cli count; the missing target does not; cli → store is down.
	if got := violations(t, res, contractLayers); got != 2 {
		t.Errorf("violations = %v, want 2; detail %q", got, res.Detail)
	}
}

func TestPythonForbiddenViolation(t *testing.T) {
	res := measureImports(t, map[string]string{
		"store/db.py":       "import forge.gh\nimport os\n",
		fileStoreRelPy:      "from ..forge import gh\n",
		fileForgePy:         "X = 1\n",
		"forge/__init__.py": "",
	}, nil, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"store"}, To: []string{"forge"}})
	if got := violations(t, res, contractForbidden); got != 2 {
		t.Errorf("violations = %v, want 2; detail %q", got, res.Detail)
	}
}

func TestPythonLayersViolation(t *testing.T) {
	res := measureImports(t, map[string]string{
		fileSrcStoreDBPy:        "from app.cli import main\nfrom . import util\nimport numpy\n",
		"src/app/store/util.py": "X = 1\n",
		"src/app/cli/main.py":   "from ..store import db\n",
	}, nil, Contract{Name: contractLayers, Kind: "layers", Layers: []string{"src/app/cli", "src/app/store"}})
	// app is found under src/; numpy is not in the repo; cli → store goes down.
	if got := violations(t, res, contractLayers); got != 1 {
		t.Errorf("violations = %v, want 1; detail %q", got, res.Detail)
	}
}

func TestFileInNoLayerIsIgnored(t *testing.T) {
	res := measureImports(t, map[string]string{
		fileGoMod:    goModRoot,
		"tools/x.go": goFile("tools", "example.com/m/cli"),
		fileCliMain:  goFile("cli"),
		fileStoreA:   goFile("store", "example.com/m/tools"),
	}, nil, importLayers)
	if got := violations(t, res, contractLayers); got != 0 {
		t.Errorf("violations = %v, want 0", got)
	}
}

func TestImportOutsideModuleIgnored(t *testing.T) {
	res := measureImports(t, map[string]string{
		fileGoMod:   goModRoot,
		fileStoreA:  goFile("store", "fmt", "example.com/other/cli", "example.com/m/nothere"),
		fileCliMain: goFile("cli"),
	}, nil, importLayers, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"store"}, To: []string{"nothere"}})
	if got := violations(t, res, contractLayers) + violations(t, res, contractForbidden); got != 0 {
		t.Errorf("violations = %v, want 0", got)
	}
}

func TestUnparsableGoFileIgnored(t *testing.T) {
	res := measureImports(t, map[string]string{
		fileGoMod:    goModRoot,
		fileStoreA:   "package store\nimport (\"example.com/m/cli\" +\n",
		"store/b.go": "not go at all import \"example.com/m/cli\"",
		fileCliMain:  goFile("cli"),
	}, nil, importLayers)
	if res.Status != StatusMeasured {
		t.Fatalf("status = %q", res.Status)
	}
	if got := violations(t, res, contractLayers); got != 0 {
		t.Errorf("violations = %v, want 0", got)
	}
}

func TestNoContractsIsNoRecord(t *testing.T) {
	res := measureImports(t, map[string]string{fileGoMod: goModRoot, fileCliMain: goFile("cli")}, nil)
	if res.Axis != importsAxis || res.Status != StatusNoContracts {
		t.Errorf("axis/status = %q/%q", res.Axis, res.Status)
	}
	if res.Head != nil || len(res.Scores) != 0 {
		t.Errorf("head = %v, scores = %+v; want none", res.Head, res.Scores)
	}
}

func TestZeroViolationsWritesZeroPerContract(t *testing.T) {
	res := measureImports(t, map[string]string{
		fileGoMod:    goModRoot,
		fileCliMain:  goFile("cli", "example.com/m/store"),
		fileStoreA:   goFile("store"),
		fileDispatch: goFile("dispatch"),
		fileForgeGH:  goFile("forge"),
	}, nil, importLayers, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"store"}, To: []string{"forge"}})
	if len(res.Scores) != 2 {
		t.Fatalf("scores = %+v, want one per contract", res.Scores)
	}
	if violations(t, res, contractLayers) != 0 || violations(t, res, contractForbidden) != 0 {
		t.Errorf("scores = %+v, want zeros", res.Scores)
	}
	if res.Head == nil || *res.Head != 0 {
		t.Errorf("head = %v, want 0", res.Head)
	}
	if !slices.Equal(res.Detail, []string{contractLayers + ": 0", contractForbidden + ": 0"}) {
		t.Errorf("detail = %q", res.Detail)
	}
}

func TestDetailListsFirstFiveViolations(t *testing.T) {
	files := map[string]string{fileGoMod: goModRoot, fileCliMain: goFile("cli"), fileDispatch: goFile("dispatch")}
	for i := range 6 {
		files[fmt.Sprintf("store/f%d.go", i)] = goFile("store", "example.com/m/cli")
	}
	res := measureImports(t, files, nil, importLayers)
	want := []string{contractLayers + ": 6"}
	for i := range 5 {
		want = append(want, fmt.Sprintf("store/f%d.go:3 → cli", i))
	}
	if !slices.Equal(res.Detail, want) {
		t.Errorf("detail = %q, want %q", res.Detail, want)
	}
}

func TestHeadIsSumOverContracts(t *testing.T) {
	res := measureImports(t, map[string]string{
		fileGoMod:   goModRoot,
		fileStoreA:  goFile("store", "example.com/m/cli", "example.com/m/forge"),
		fileCliMain: goFile("cli"),
		fileForgeGH: goFile("forge"),
	}, nil, importLayers, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"store"}, To: []string{"forge"}})
	if res.Head == nil || *res.Head != 2 {
		t.Errorf("head = %v, want 2", res.Head)
	}
}

func TestGoSameModulePathPrefersEnclosingModule(t *testing.T) {
	// Two go.mod files share a module path; the importer's own module wins, whatever the map order.
	for range 5 {
		res := measureImports(t, map[string]string{
			"a/go.mod":       goModRoot,
			"b/go.mod":       goModRoot,
			"a/cli/main.go":  goFile("cli"),
			"b/cli/main.go":  goFile("cli"),
			"b/store/db.go":  goFile("store", "example.com/m/cli"),
			"a/store/sub.go": goFile("store"),
		}, nil, Contract{Name: contractLayers, Kind: "layers", Layers: []string{"b/cli", "b/store"}})
		if got := violations(t, res, contractLayers); got != 1 {
			t.Fatalf("violations = %v, want 1 (b/store → b/cli); detail %q", got, res.Detail)
		}
	}
}

func TestPythonAbsoluteFallsBackToSrc(t *testing.T) {
	// app exists at the root, but app/cli only under src/.
	res := measureImports(t, map[string]string{
		"app/other.py":        "X = 1\n",
		"src/app/cli/main.py": "X = 1\n",
		fileSrcStoreDBPy:      "from app.cli import main\n",
	}, nil, Contract{Name: contractLayers, Kind: "layers", Layers: []string{"src/app/cli", "src/app/store"}})
	if got := violations(t, res, contractLayers); got != 1 {
		t.Errorf("violations = %v, want 1; detail %q", got, res.Detail)
	}
}

func TestPythonRelativeImportOutsideRepoIgnored(t *testing.T) {
	res := measureImports(t, map[string]string{
		fileStoreRelPy: "from ...forge import gh\n",
		fileForgePy:    "X = 1\n",
	}, nil, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"store"}, To: []string{"forge"}})
	if got := violations(t, res, contractForbidden); got != 0 {
		t.Errorf("violations = %v, want 0; detail %q", got, res.Detail)
	}
}

func TestMissingContractPathIsInDetail(t *testing.T) {
	res := measureImports(t, map[string]string{
		fileGoMod:   goModRoot,
		fileCliMain: goFile("cli"),
		fileStoreA:  goFile("store", "example.com/m/cli"),
	}, nil, importLayers, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"store", "cli/main.go"}, To: []string{"forge"}})
	if res.Status != StatusMeasured || violations(t, res, contractLayers) != 1 || violations(t, res, contractForbidden) != 0 {
		t.Fatalf("status = %q, scores = %+v; a missing path changes neither", res.Status, res.Scores)
	}
	want := []string{
		contractLayers + ": 1", "store/a.go:3 → cli", contractLayers + ": pad dispatch bestaat niet",
		contractForbidden + ": 0", contractForbidden + ": pad forge bestaat niet",
	}
	if !slices.Equal(res.Detail, want) {
		t.Errorf("detail = %q, want %q", res.Detail, want)
	}
}

func TestTSJSSpecifierFindsTSFile(t *testing.T) {
	// NodeNext style: './gh.js' names the source gh.ts, './view.jsx' names view.tsx.
	res := measureImports(t, map[string]string{
		"web/store/db.ts":    "import { gh } from '../forge/gh.js'\nimport { v } from '../forge/view.jsx'\n",
		"web/forge/gh.ts":    "export const gh = 1\n",
		"web/forge/view.tsx": "export const v = 1\n",
	}, nil, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"web/store"}, To: []string{"web/forge"}})
	if got := violations(t, res, contractForbidden); got != 2 {
		t.Errorf("violations = %v, want 2; detail %q", got, res.Detail)
	}
}

func TestPythonFromImportsSubmodule(t *testing.T) {
	// `from app import cli` imports the package app/cli, not app itself.
	res := measureImports(t, map[string]string{
		"src/app/__init__.py":     "",
		"src/app/cli/__init__.py": "",
		fileSrcStoreDBPy:          "from app import cli\n",
	}, nil, Contract{Name: contractLayers, Kind: "layers", Layers: []string{"src/app/cli", "src/app/store"}})
	if got := violations(t, res, contractLayers); got != 1 {
		t.Errorf("violations = %v, want 1; detail %q", got, res.Detail)
	}
}

func TestPythonRelativeFromImportsSubmodule(t *testing.T) {
	// `from .. import forge` in store/ imports the package forge at the root.
	res := measureImports(t, map[string]string{
		fileStoreRelPy: "from .. import forge\n",
		fileForgePy:    pyConst,
	}, nil, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"store"}, To: []string{"forge"}})
	if got := violations(t, res, contractForbidden); got != 1 {
		t.Errorf("violations = %v, want 1; detail %q", got, res.Detail)
	}
}

func TestPythonFromImportsNameFallsBackToModule(t *testing.T) {
	// helper is a name in forge/gh.py, not a submodule: the target is forge/gh.py.
	res := measureImports(t, map[string]string{
		"store/db.py": "from forge.gh import helper\n",
		fileForgePy:   pyConst,
	}, nil, Contract{Name: contractForbidden, Kind: "forbidden", From: []string{"store"}, To: []string{"forge"}})
	if got := violations(t, res, contractForbidden); got != 1 {
		t.Errorf("violations = %v, want 1; detail %q", got, res.Detail)
	}
	if !slices.Contains(res.Detail, "store/db.py:1 → forge/gh.py") {
		t.Errorf("detail = %q", res.Detail)
	}
}
