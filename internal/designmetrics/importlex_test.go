package designmetrics

import (
	"slices"
	"testing"
)

func TestLexJSImports(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []rawImport
	}{
		{"default import", "import x from './a'\n", []rawImport{{1, "./a", true, ""}}},
		{"side-effect import", "\nimport './b';\n", []rawImport{{2, "./b", true, ""}}},
		{"named import over lines", "import {\n  a,\n  b as c,\n} from './n'\n", []rawImport{{4, "./n", true, ""}}},
		{"export star", `export * from "../c"` + "\n", []rawImport{{1, "../c", true, ""}}},
		{"export named", "export { a } from './x'\n", []rawImport{{1, "./x", true, ""}}},
		{"require", "const d = require('./d')\n", []rawImport{{1, "./d", true, ""}}},
		{"dynamic import", "await import('./e')\n", []rawImport{{1, "./e", true, ""}}},
		{"template literal", "import x from `./t`\n", []rawImport{{1, "./t", true, ""}}},
		{"package name", "import react from 'react'\nrequire('lodash')\n", nil},
		{"line comment", "// import x from './a'\n", nil},
		{"block comment", "/* import x from './a'\nrequire('./b') */\n", nil},
		{"inside a string", `const s = "import x from './a'"` + "\n", nil},
		{"inside a template", "const s = `require('./a')`\n", nil},
		{"line after multi-line template", "const s = `a\nb`\nimport y from './y'\n", []rawImport{{3, "./y", true, ""}}},
		{"stray quote in JSX text ends at the line", "const p = <p>Don't</p>\nconst d = require('./d')\n", []rawImport{{2, "./d", true, ""}}},
		{"stray double quote ends at the line", "const p = <p>5\" wide</p>\nimport e from \"./e\"\n", []rawImport{{2, "./e", true, ""}}},
		{"escaped quote", `const s = 'it\'s'; import z from './z'` + "\n", []rawImport{{1, "./z", true, ""}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := jsImports(tt.src); !slices.Equal(got, tt.want) {
				t.Errorf("jsImports(%q) = %+v, want %+v", tt.src, got, tt.want)
			}
		})
	}
}

func TestLexPythonImports(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []rawImport
	}{
		{"import dotted", "import a.b\n", []rawImport{{1, "a.b", false, ""}}},
		{"import list with alias", "import a.b as ab, c\n", []rawImport{{1, "a.b", false, ""}, {1, "c", false, ""}}},
		{"from import", "\nfrom a.b import c\n", []rawImport{{2, "a.b", false, "c"}}},
		{"from dot", "from . import x\n", []rawImport{{1, ".", true, "x"}}},
		{"from parent module", "from ..a import b\n", []rawImport{{1, "..a", true, "b"}}},
		{"indented import", "def f():\n    import a\n", []rawImport{{2, "a", false, ""}}},
		{"from import list", "from a import b as bb, c\n", []rawImport{{1, "a", false, "b,c"}}},
		{"from import parenthesized", "from a import (\n    b,\n    c,\n)\nimport d\n", []rawImport{{1, "a", false, "b,c"}, {5, "d", false, ""}}},
		{"from import star", "from a import *\n", []rawImport{{1, "a", false, ""}}},
		{"comment", "# import a\n", nil},
		{"string", "s = 'import a'\n", nil},
		{"docstring", "\"\"\"\nimport a\nfrom b import c\n\"\"\"\nimport d\n", []rawImport{{5, "d", false, ""}}},
		{"not an import", "important = 1\nfromage = 2\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pyImports(tt.src); !slices.Equal(got, tt.want) {
				t.Errorf("pyImports(%q) = %+v, want %+v", tt.src, got, tt.want)
			}
		})
	}
}
